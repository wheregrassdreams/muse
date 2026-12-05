package navigationrail

// TestTheCardCoversTheRail renders the open hover card at 2× in both
// appearances: the card's right edge must sit on the rail column's right edge,
// and the teeth it covers must not show through. It is inert without
// MUSE_RAILPANEL_RENDER_DIR, like the rail's own shots.

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"muse/theme"
)

const (
	cardRenderWidth  = 360
	cardRenderHeight = 420
)

func TestTheCardCoversTheRail(t *testing.T) {
	dir := os.Getenv("MUSE_RAILPANEL_RENDER_DIR")
	if dir == "" {
		t.Skip("MUSE_RAILPANEL_RENDER_DIR is unset; visual shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, appearance := range []struct {
		name string
		dark bool
	}{{"dark", true}, {"light", false}} {
		renderCardAppearance(t, dir, appearance.name, appearance.dark)
	}
}

func cardFrame(dark bool) Frame {
	md := theme.MarkdownColors(dark)
	return Frame{
		Visible: true, Revision: 1, Active: 2,
		Items: []Item{
			{Offset: 0, Level: 1}, {Offset: 100, Level: 2}, {Offset: 200, Level: 3},
			{Offset: 300, Level: 2}, {Offset: 400, Level: 3}, {Offset: 500, Level: 2},
		},
		MarkerColor: md.Marker,
		ActiveColor: md.Heading,
		HoverColor:  theme.EditorColors(dark).Muted,
	}
}

func renderCardAppearance(t *testing.T, dir, name string, dark bool) {
	t.Helper()
	base := ui.LightTheme()
	if dark {
		base = ui.DarkTheme()
	}
	page := theme.Paper(dark)
	bounds := ui.Rect{X: 0, Y: 0, W: cardRenderWidth, H: cardRenderHeight}
	strip := ui.Rect{X: bounds.W - Width - Inset, Y: Inset, W: Width, H: bounds.H - 2*Inset}
	var pitch float32
	ys := Positions(nil, 6, strip.H, &pitch)

	handle := NewHandle()
	frame := cardFrame(dark)
	preview := func(int) Preview {
		return Preview{Title: "Attachment gallery", Excerpt: "Wikimedia WebP landscape", Level: 2}
	}
	tt := ui.NewTesterWith(func(c *ui.Context) {
		c.SetTheme(base)
		ui.Column(c).Fill().Background(page).Children(func() {
			handle.Draw(c, bounds, frame, Panel{}, preview, nil)
		})
	}, cardRenderWidth, cardRenderHeight, ui.TesterOptions{})
	tt.SetScale(renderScale)
	tt.Frame()

	// Hover the third tooth so the card sits on its row and covers the rail.
	x := strip.X + strip.W - TickLength/2
	tt.Move(x, strip.Y+ys[2])
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()

	img := tt.Image()
	if img == nil {
		t.Fatal("the tester drew no image")
	}
	card := PreviewCardRect(bounds, strip, strip.Y+ys[2])
	if got, want := card.X+card.W, strip.X+strip.W; got != want {
		t.Fatalf("%s: card right edge %.1f, want the column's %.1f", name, got, want)
	}
	// The teeth must not read through the card: its surface is the page's own,
	// so absence of ink is the proof that the rail is covered.
	for i := 1; i < 4; i++ {
		if ink := pixelAt(img, sampleX(strip), int((strip.Y+ys[i])*renderScale)); differs(ink, page) {
			t.Fatalf("%s: tooth %d shows through the open card at %v", name, i+1, ink)
		}
	}
	// And the card really is there: its content ink sits left of the column.
	contentInk := false
	for px := int(card.X * renderScale); px < int((card.X+card.W)*renderScale); px++ {
		if differs(pixelAt(img, px, int((card.Y+card.H/2)*renderScale)), page) {
			contentInk = true
			break
		}
	}
	if !contentInk {
		t.Fatalf("%s: the open card painted nothing", name)
	}
	writeRailShot(t, dir, name+"-card-open", img)
}

func writeRailShot(t *testing.T, dir, name string, img image.Image) {
	t.Helper()
	f, err := os.Create(filepath.Join(dir, name+".png"))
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
