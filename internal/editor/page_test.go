package editor

import (
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/zlayers"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var clipCanvas = color.RGBA{210, 214, 220, 255}

// clipRowScene renders a table taller than the page, scrolled so a row's
// handle sits above the page's top edge while the pointer is still inside the
// row. withLayer false is the window before the page clip: the handle is an
// unclipped overlay and paints into the strip above the page.
func clipRowScene(t *testing.T, withLayer bool) (*ui.Tester, ui.Rect, float32) {
	t.Helper()
	src := "intro\n\n| head | second |\n| --- | --- |\n" + strings.Repeat("| value | data |\n", 30)
	e := New(src, Options{FontSize: 16, MaxWidth: 600, PadX: 20, PageRadius: 11})
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.RGB(clipCanvas.R, clipCanvas.G, clipCanvas.B)).Children(func() {
			ui.Column(c).Fill().Padding(80, 40, 20, 40).Children(func() {
				if withLayer {
					zlayers.Begin(c)
					defer zlayers.End()
				}
				e.View(c).Grow(1)
			})
		})
	}, 700, 500)
	tt.SetScale(2)
	tt.Frame()
	tt.Frame()

	table := func() *leaf {
		for _, l := range e.leaves {
			if l.kind == kTable && l.geom != nil && len(l.geom.rowY) > 3 {
				return l
			}
		}
		return nil
	}()
	if table == nil {
		t.Fatal("the fixture has no table")
	}
	r := 2
	rowStart := table.y + table.geom.rowY[r]
	rowEnd := table.y + table.geom.rowY[r+1]
	// The row's centre is 6 DIP above the page's top edge, so its handle is
	// half in the strip; the pointer 2 DIP inside the page is still in the
	// row, which is what makes the handle show.
	scroll := (rowStart+rowEnd)/2 + 6
	if !e.RestorePosition(0, scroll) {
		t.Fatal("the editor could not take the scroll")
	}
	tt.Frame()
	tt.Frame()

	for _, l := range e.leaves {
		if l.kind == kTable && l.geom != nil {
			table = l
			break
		}
	}
	viewport := e.ViewportBounds()
	tt.Move(viewport.X+table.x+2, viewport.Y+2)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	return tt, ui.Rect{X: viewport.X, Y: viewport.Y, W: viewport.W, H: viewport.H}, viewport.X + table.x
}

// TestPageClipKeepsAScrolledRowHandleInsideThePage is the structural test: the
// row and its handle have scrolled past the page's top, and the handle must be
// cut at the page edge rather than paint into the strip above it. The whole
// strip is scanned, so row ink that escaped would fail the test too.
func TestPageClipKeepsAScrolledRowHandleInsideThePage(t *testing.T) {
	beforeTT, beforePage, beforeX := clipRowScene(t, false)
	afterTT, page, x := clipRowScene(t, true)
	if beforeX != x || page != beforePage {
		t.Fatalf("the two scenes differ: handle x %v/%v page %+v/%+v", beforeX, x, beforePage, page)
	}
	if os.Getenv("TARN_SHOTS") != "" {
		for name, tt := range map[string]*ui.Tester{"zlayers-row-handle-before": beforeTT, "zlayers-row-handle": afterTT} {
			f, err := os.Create(filepath.Join(os.Getenv("TARN_SHOTS"), name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, tt.Image()); err != nil {
				f.Close()
				t.Fatal(err)
			}
			f.Close()
		}
	}
	// The render is 2x.
	at := func(tt *ui.Tester, x, y int) color.RGBA { return tt.Image().RGBAAt(x*2, y*2) }
	y := int(page.Y) - 4
	if got := at(beforeTT, int(x), y); got == clipCanvas {
		t.Fatalf("before the clip, the handle did not paint in the strip: %v", got)
	}
	if got := at(afterTT, int(x), y); got != clipCanvas {
		t.Fatalf("after the clip, the handle paints in the strip: %v", got)
	}
	if got := at(afterTT, int(x), int(page.Y)+2); int(got.B)-int(got.R) < 40 {
		t.Fatalf("after the clip, the handle inside the page is gone: %v", got)
	}
	img := afterTT.Image()
	for py := 0; py < int(page.Y); py++ {
		for px := int(page.X); px < int(page.X+page.W); px++ {
			if got := img.RGBAAt(px*2, py*2); got != clipCanvas {
				t.Fatalf("block-owned paint above the page at %d,%d: %v", px, py, got)
			}
		}
	}
}

// testChromeInset stands in for the app's editorHeaderH: the strip of window
// chrome the note scrolls under.
const testChromeInset float32 = 44

// testMetadataRowHeight mirrors the properties row above a note. The fixture
// below only needs its height (properties' own tests pin the row's contents);
// importing the properties host here would point the editor's tests back into
// the app layer.
const testMetadataRowHeight float32 = 24

// pageRhythm is a note with the workbench's metadata row above it.
type pageRhythm struct {
	h   *harness
	row ui.Rect
}

// newPageRhythm runs a note in a frame with a metadata row header. Without
// metadata the header draws no row at all, exactly as the properties host
// does for a note with no type, backlinks or summary.
func newPageRhythm(t *testing.T, src string, withMetadata bool) *pageRhythm {
	t.Helper()
	h := newHarness(t, src)
	var headerRow ui.Handle
	var row ui.Rect
	opts := h.e.Options()
	opts.TopInset = testChromeInset
	opts.HeaderHeight = testMetadataRowHeight
	opts.Header = func(c *ui.Context) {
		row = headerRow.Bounds(c)
		ui.Column(c).Bind(&headerRow).Children(func() {
			if !withMetadata {
				return
			}
			ui.Row(c).Height(testMetadataRowHeight).Shrink(0).FillWidth().Gap(8).AlignItems(ui.Center)
		})
	}
	h.e.SetOptions(opts)
	for i := 0; i < 3; i++ {
		h.frame()
	}
	return &pageRhythm{h: h, row: row}
}

// pageInsetTop is where the page's first ink starts: the page inset below
// the chrome the note scrolls under.
func (p *pageRhythm) pageInsetTop() float32 {
	return p.h.e.viewport.Y + testChromeInset + pageInset
}

func (p *pageRhythm) rowTop() float32    { return p.row.Y + p.h.e.scroll.Y }
func (p *pageRhythm) rowBottom() float32 { return p.rowTop() + p.row.H }

func (p *pageRhythm) title() *leaf {
	return p.leafWhere(func(l *leaf) bool { return l.kind == kHeading })
}

// body is the first paragraph after the title, below any blank lines.
func (p *pageRhythm) body() *leaf {
	seenTitle := false
	return p.leafWhere(func(l *leaf) bool {
		if l.kind == kHeading {
			seenTitle = true
			return false
		}
		return seenTitle && l.kind == kPara
	})
}

func (p *pageRhythm) leafWhere(match func(*leaf) bool) *leaf {
	for _, l := range p.h.e.leaves {
		if match(l) {
			return l
		}
	}
	return nil
}

// TestPageStartsAtTheInset: the page's first ink, the metadata row, sits the
// page inset below the chrome it scrolls under — not a fifth of a window.
func TestPageStartsAtTheInset(t *testing.T) {
	p := newPageRhythm(t, "# The title\n\nBody paragraph here.\n", true)
	if got := p.rowTop() - p.pageInsetTop(); math.Abs(float64(got)) > 2 {
		t.Fatalf("metadata row starts %.1f DIP from the page inset, want within 2 (row top %.1f, inset %.1f)", got, p.rowTop(), p.pageInsetTop())
	}
	if p.row.H != testMetadataRowHeight {
		t.Fatalf("metadata row is %.1f high, want %v", p.row.H, testMetadataRowHeight)
	}
}

// TestPageRhythm: the metadata row, the title and the body keep one rhythm:
// the title starts metadataToTitle below the row, the body titleToBody below
// the title, with the title's own top margin dropped.
func TestPageRhythm(t *testing.T) {
	p := newPageRhythm(t, "# The title\n\nBody paragraph here.\n", true)
	title, body := p.title(), p.body()
	if title == nil || body == nil {
		t.Fatalf("the fixture has no title or body: %d leaves", len(p.h.e.leaves))
	}
	if title.y != p.h.e.padTop {
		t.Fatalf("title starts at %.1f, want the page padTop %.1f with no stacked margin", title.y, p.h.e.padTop)
	}
	if got := title.y - p.rowBottom(); math.Abs(float64(got-metadataToTitle)) > 1 {
		t.Fatalf("metadata row bottom to the title's first line top = %.1f, want %v ±1", got, metadataToTitle)
	}
	if got := body.y - (title.y + title.h); math.Abs(float64(got-titleToBody)) > 2 {
		t.Fatalf("title's last line bottom to the body's first line top = %.1f, want %v ±2", got, titleToBody)
	}
}

// TestPageWithoutMetadataStartsAtTheInset: a note with no type, backlinks or
// summary shows no row and starts with its title at the same page inset.
func TestPageWithoutMetadataStartsAtTheInset(t *testing.T) {
	p := newPageRhythm(t, "# The title\n\nBody paragraph here.\n", false)
	if p.row.H != 0 {
		t.Fatalf("an empty metadata model drew a %.1f high row", p.row.H)
	}
	title := p.title()
	if title == nil {
		t.Fatal("the fixture has no title")
	}
	if want := float32(testChromeInset + pageInset); math.Abs(float64(title.y-p.h.e.viewport.Y-want)) > 2 {
		t.Fatalf("title starts at %.1f, want the page inset %.1f ±2", title.y-p.h.e.viewport.Y, want)
	}
}

// TestDeepScrollKeepsThePageRhythm: scrolling must not add or drop padding:
// the row, the title and the body keep their document-space rhythm.
func TestDeepScrollKeepsThePageRhythm(t *testing.T) {
	src := "# The title\n\n"
	for i := 0; i < 60; i++ {
		src += "A paragraph that gives the page room to scroll.\n\n"
	}
	p := newPageRhythm(t, src, true)
	title, body := p.title(), p.body()
	titleY, bodyY := title.y, body.y
	rowBottom := p.rowBottom()
	padTop := p.h.e.padTop
	p.h.tt.Wheel(500, 400, 0, 900)
	p.h.tt.Advance(300 * time.Millisecond)
	p.h.frame()
	p.h.frame()
	if p.h.e.scroll.Y < 200 {
		t.Fatalf("the fixture did not scroll: y=%.1f", p.h.e.scroll.Y)
	}
	if p.h.e.padTop != padTop {
		t.Fatalf("scrolling changed padTop from %.1f to %.1f", padTop, p.h.e.padTop)
	}
	if title.y != titleY || body.y != bodyY {
		t.Fatalf("scrolling moved the page: title %.1f→%.1f body %.1f→%.1f", titleY, title.y, bodyY, body.y)
	}
	if got := title.y - rowBottom; math.Abs(float64(got-metadataToTitle)) > 1 {
		t.Fatalf("metadata row bottom to the title's first line top = %.1f after scrolling, want %v ±1", got, metadataToTitle)
	}
	if got := body.y - (title.y + title.h); math.Abs(float64(got-titleToBody)) > 2 {
		t.Fatalf("title's last line bottom to the body's first line top = %.1f after scrolling, want %v ±2", got, titleToBody)
	}
}
