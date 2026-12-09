package nativeui

import (
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	editorui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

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
	warm := ui.NewTester(func(c *ui.Context) { e.View(c) }, pageW, pageH)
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
	tt := ui.NewTesterWith(func(c *ui.Context) {
		ui.Row(c).Fill().Background(theme.Canvas(dark)).Children(func() {
			ui.Box(c).Width(pageW).Height(pageH).Clip().Background(theme.Paper(dark)).Children(func() {
				e.View(c)
			})
			ui.Box(c).Width(cardAt.W + 2*cardAt.X).Height(pageH).Children(func() {
				renderTabPreviewCard(c, st, dark, 1, cardAt, func(p *ui.Painter) {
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
	}, int(pageW+2*cardAt.X+cardAt.W), int(pageH), ui.TesterOptions{Dark: dark})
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
