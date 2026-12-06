package nativeui

// An image tab's hover card is the picture, not its bytes read as a page. The
// card decodes the file at its own size and captions it with the source
// dimensions and format; the Markdown miniature never runs for it.

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func magentaPixelsIn(t *testing.T, tt *ui.Tester, at ui.Rect) int {
	t.Helper()
	img := tt.Image()
	if img == nil {
		t.Fatal("no frame")
	}
	b := img.Bounds()
	count := 0
	for y := max(int(at.Y), b.Min.Y); y < min(int(at.Y+at.H), b.Max.Y); y++ {
		for x := max(int(at.X), b.Min.X); x < min(int(at.X+at.W), b.Max.X); x++ {
			c := img.RGBAAt(x, y)
			if c.R > 200 && c.G < 80 && c.B > 200 {
				count++
			}
		}
	}
	return count
}

// waitTabPreviewPicture pumps frames until the card's decode publishes a
// bitmap, the way a real window would redraw on the loader's invalidation.
func waitTabPreviewPicture(t *testing.T, tt *ui.Tester, a *App) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if a.tabPreview.picture.bitmap() != nil {
			tt.Frame()
			return
		}
		if time.Now().After(deadline) {
			asset := a.tabPreview.picture.asset
			if asset == nil {
				t.Fatal("the image tab's preview never started a decode")
			}
			t.Fatalf("the image tab's preview never decoded its picture: loaded=%v failed=%v err=%v",
				asset.Loaded(), asset.Failed(), asset.Failure())
		}
		tt.Advance(20 * time.Millisecond)
		time.Sleep(2 * time.Millisecond)
	}
}

func TestAnImageTabsHoverCardIsAPictureWithItsFacts(t *testing.T) {
	dir := t.TempDir()
	path := writeImageTabPicture(t, dir, "photo.png")
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	a.openNoteInTab(path)

	tt := tabPreviewWindow(a, 640, 420)
	parsesBefore := tabPreviewPageBuilds
	pill := hoverTab(t, a, tt, tabByPath(t, a, "photo.png"))
	tt.Move(pill.X+pill.W/2, pill.Y+pill.H/2)
	tt.Frame()
	tt.Advance(800 * time.Millisecond)

	if !a.tabPreview.shown {
		t.Fatal("the image tab's card did not open")
	}
	if got := a.tabPreview.picture.path; got == "" {
		t.Fatalf("the card holds no picture; page=%+v", a.tabPreview.page)
	}
	// The card must not have read the image bytes as Markdown: no page may
	// exist for this tab, and the parse counter must not have moved.
	if page := a.tabPreview.page; page.ready || page.doc != nil || page.source != "" || page.path != "" {
		t.Fatalf("the image tab built a Markdown page: %+v", page)
	}
	if got := tabPreviewPageBuilds; got != parsesBefore {
		t.Fatalf("the image tab parsed its bytes as Markdown: %d builds, want %d", got, parsesBefore)
	}

	waitTabPreviewPicture(t, tt, a)
	// 80 x 60 is the width and height writeImageTabPicture creates.
	if want := "80 × 60 · PNG"; !tt.HasText(want) {
		t.Fatalf("the card has no %q caption: %v", want, tt.Texts())
	}
	at := a.tabPreview.at
	if got := magentaPixelsIn(t, tt, at); got == 0 {
		t.Fatalf("the card at %+v draws no picture pixels", at)
	}
}
