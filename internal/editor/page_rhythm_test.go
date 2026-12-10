package editor

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	propertypanel "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/properties"
)

// testChromeInset stands in for the app's editorHeaderH: the strip of window
// chrome the note scrolls under.
const testChromeInset float32 = 44

// pageRhythm is a note with the workbench's real metadata row above it.
type pageRhythm struct {
	h   *harness
	row ui.Rect
}

// newPageRhythm runs a note in a frame with a document header drawn by the
// properties host. An empty model draws no row at all.
func newPageRhythm(t *testing.T, src string, model propertypanel.ViewModel) *pageRhythm {
	t.Helper()
	host := propertypanel.NewHost(propertypanel.Ports{
		Project: func(map[string]propertypanel.FieldPreference) propertypanel.Projection {
			return propertypanel.Projection{Markdown: true, Model: model}
		},
	})
	h := newHarness(t, src)
	var headerRow ui.Handle
	var row ui.Rect
	opts := h.e.Options()
	opts.TopInset = testChromeInset
	opts.HeaderHeight = propertypanel.MetadataRowHeight
	opts.Header = func(c *ui.Context) {
		row = headerRow.Bounds(c)
		ui.Column(c).Bind(&headerRow).Children(func() { host.RenderSummary(c) })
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
	p := newPageRhythm(t, "# The title\n\nBody paragraph here.\n", propertypanel.ViewModel{
		DocumentType:  "note",
		BacklinkCount: 2,
		Summary:       []propertypanel.Field{{Key: "status", Label: "Status", DisplayValue: "Draft", Editable: true}},
	})
	if got := p.rowTop() - p.pageInsetTop(); math.Abs(float64(got)) > 2 {
		t.Fatalf("metadata row starts %.1f DIP from the page inset, want within 2 (row top %.1f, inset %.1f)", got, p.rowTop(), p.pageInsetTop())
	}
	if p.row.H != propertypanel.MetadataRowHeight {
		t.Fatalf("metadata row is %.1f high, want %v", p.row.H, propertypanel.MetadataRowHeight)
	}
}

// TestPageRhythm: the metadata row, the title and the body keep one rhythm:
// the title starts metadataToTitle below the row, the body titleToBody below
// the title, with the title's own top margin dropped.
func TestPageRhythm(t *testing.T) {
	p := newPageRhythm(t, "# The title\n\nBody paragraph here.\n", propertypanel.ViewModel{
		DocumentType:  "note",
		BacklinkCount: 2,
		Summary:       []propertypanel.Field{{Key: "status", Label: "Status", DisplayValue: "Draft", Editable: true}},
	})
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
	p := newPageRhythm(t, "# The title\n\nBody paragraph here.\n", propertypanel.ViewModel{})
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
	p := newPageRhythm(t, src, propertypanel.ViewModel{DocumentType: "note", BacklinkCount: 2})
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
