package nativeui

// The inspector motion measurement, on the real window: the properties
// panel's own header ("属性") is the marker, so every number below is read
// from the same content the user sees, not from a stand-in.
//
// Open and close are sampled one refresh at a time; each sample records
// whether the header composed at all and where its leading edge is. The
// header's x is the card's leading edge plus a fixed inset, so its frame-to-
// frame movement is the sheet's own, and a sample without the header is a
// frame that painted no properties content.
//
// TARN_INSPECTOR_MOTION_DIR also writes the frames as PNGs and the samples as
// CSV:
//
//	TARN_INSPECTOR_MOTION_DIR=/tmp/muse-inspector-motion \
//	  go test ./nativeui -run TestInspectorMotionFrames -v

import (
	"encoding/csv"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	propertypanel "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/properties"
	shellui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/shell"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// inspectorHeaderLabel is the properties panel's title: composed only while
// the feature draws its card.
const inspectorHeaderLabel = "属性"

// inspectorMotionWidth is the test window's width, the frame the sheet's
// settled position is measured against.
const inspectorMotionWidth = 1400

type inspectorAppFrame struct {
	Step   int
	AtMS   float64
	Found  bool
	Header float32 // the header's leading edge (DIP)
}

// TestInspectorMotionFrames measures the sheet's open and close on the real
// window and fails when the motion is not one continuous slide of the real
// content: a frame that puts the card at full size before the slide starts,
// or a frame that drops the card while the sheet is still open.
func TestInspectorMotionFrames(t *testing.T) {
	a, tt, _, _ := newMediaShotApp(t)
	// The desktop's motion is the subject; the shot fixture settles with it
	// reduced, which would land every frame on the target at once.
	tt.SetPreferences(ui.Preferences{})

	a.propertiesPanel.Close()
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()

	// The settled open position is known from the layout's own arithmetic:
	// the card, the seam's half and the window's inset on each side.
	full := shellui.PaneSeam/2 + propertypanel.SheetWidth + appearance.CanvasInset + appearance.FrameInsets().Right
	openSheetX := inspectorMotionWidth - full

	openSamples := measureInspectorMotion(t, "open", tt, func() { a.propertiesPanel.Open() })
	settled := openSamples[len(openSamples)-1]
	if !settled.Found {
		t.Fatal("the inspector's header never composed after opening")
	}
	cardInset := settled.Header - openSheetX
	closeSamples := measureInspectorMotion(t, "close", tt, func() { a.propertiesPanel.Close() })

	logInspectorSamples(t, "open", openSamples, cardInset)
	logInspectorSamples(t, "close", closeSamples, cardInset)
	dumpInspectorSamples(t, "open", openSamples, cardInset)
	dumpInspectorSamples(t, "close", closeSamples, cardInset)

	checkInspectorOpen(t, openSamples, cardInset, openSheetX)
	checkInspectorClose(t, closeSamples, cardInset)
}

// measureInspectorMotion flips the panel and samples the next 400 ms at half
// a refresh, so no painted frame is skipped.
func measureInspectorMotion(t *testing.T, name string, tt *ui.Tester, flip func()) []inspectorAppFrame {
	t.Helper()
	flip()
	tt.Frame()
	samples := []inspectorAppFrame{sampleInspectorFrame(0, 0, tt, name)}
	for i := 1; i <= 50; i++ {
		tt.Advance(8 * time.Millisecond)
		samples = append(samples, sampleInspectorFrame(i, float64(i)*8, tt, name))
	}
	return samples
}

// sampleInspectorFrame reads the header's box and, when asked, writes the
// frame out as a PNG.
func sampleInspectorFrame(step int, atMS float64, tt *ui.Tester, name string) inspectorAppFrame {
	f := inspectorAppFrame{Step: step, AtMS: atMS}
	if box, ok := tt.Find(inspectorHeaderLabel); ok {
		f.Found = true
		f.Header = box.X
	}
	if img := tt.Image(); img != nil {
		if dir := os.Getenv("TARN_INSPECTOR_MOTION_DIR"); dir != "" {
			path := filepath.Join(dir, fmt.Sprintf("%s-%03d.png", name, step))
			if err := os.MkdirAll(dir, 0o755); err != nil {
				panic(err)
			}
			file, err := os.Create(path)
			if err != nil {
				panic(err)
			}
			if err := png.Encode(file, shotBackground(img)); err != nil {
				panic(err)
			}
			_ = file.Close()
		}
	}
	return f
}

func logInspectorSamples(t *testing.T, name string, samples []inspectorAppFrame, cardInset float32) {
	t.Helper()
	for _, f := range samples {
		if !f.Found && f.Step%4 != 0 {
			continue
		}
		if !f.Found {
			t.Logf("%s step=%2d t=%4.0fms found=false: no card", name, f.Step, f.AtMS)
			continue
		}
		t.Logf("%s step=%2d t=%4.0fms headerX=%7.2f sheetX=%7.2f",
			name, f.Step, f.AtMS, f.Header, f.Header-cardInset)
	}
}

// dumpInspectorSamples writes the samples as CSV next to the PNGs.
func dumpInspectorSamples(t *testing.T, name string, samples []inspectorAppFrame, cardInset float32) {
	t.Helper()
	dir := os.Getenv("TARN_INSPECTOR_MOTION_DIR")
	if dir == "" {
		return
	}
	file, err := os.Create(filepath.Join(dir, "app-"+name+".csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	w := csv.NewWriter(file)
	_ = w.Write([]string{"step", "at_ms", "found", "header_x", "sheet_x"})
	for _, f := range samples {
		_ = w.Write([]string{fmt.Sprint(f.Step), fmt.Sprintf("%.0f", f.AtMS), fmt.Sprint(f.Found),
			fmt.Sprintf("%.2f", f.Header), fmt.Sprintf("%.2f", f.Header-cardInset)})
	}
	w.Flush()
}

// checkInspectorOpen holds the open motion to one slide that carries the
// content: the frame before the slide starts draws no card at all, then every
// frame draws it, and its edge only moves toward the window's edge.
func checkInspectorOpen(t *testing.T, samples []inspectorAppFrame, cardInset, openSheetX float32) {
	t.Helper()
	if samples[0].Found {
		t.Errorf("open: the flip frame composed the card at x=%.1f before the slide started; the sheet is drawn bare at full size for that frame, which is the flash", samples[0].Header)
	}
	firstFound := -1
	last := float32(0)
	for _, f := range samples[1:] {
		if !f.Found {
			if firstFound >= 0 {
				t.Errorf("open step %d (t=%.0fms): the card vanished after being drawn; a blank frame", f.Step, f.AtMS)
			}
			continue
		}
		if firstFound < 0 {
			firstFound = f.Step
			if f.Step > 3 {
				t.Errorf("open: the card only appeared at step %d (t=%.0fms), after the slide had started", f.Step, f.AtMS)
			}
		}
		if last != 0 && f.Header > last+0.01 {
			t.Errorf("open step %d (t=%.0fms): the card's edge went back to %.1f after %.1f", f.Step, f.AtMS, f.Header, last)
		}
		last = f.Header
	}
	if firstFound < 0 {
		t.Fatal("open: the card never composed")
	}
	if want := openSheetX + cardInset; absFloat(last-want) > 0.6 {
		t.Errorf("open: the card settled at %.1f, want %.1f", last, want)
	}
}

// checkInspectorClose holds the close to a slide that keeps the content until
// the sheet is gone: the card is drawn in the flip frame and every frame
// after it while the sheet still has width, and gone once it has closed.
func checkInspectorClose(t *testing.T, samples []inspectorAppFrame, cardInset float32) {
	t.Helper()
	if !samples[0].Found {
		t.Errorf("close: the flip frame dropped the card, so the sheet slides shut empty")
	}
	last := float32(0)
	gone := false
	for _, f := range samples {
		if !f.Found {
			gone = true
			continue
		}
		if gone {
			t.Errorf("close step %d (t=%.0fms): the card came back at x=%.1f after disappearing", f.Step, f.AtMS, f.Header)
		}
		if last != 0 && f.Header < last-0.01 {
			t.Errorf("close step %d (t=%.0fms): the card's edge went back to %.1f after %.1f", f.Step, f.AtMS, f.Header, last)
		}
		last = f.Header
	}
	if !gone {
		t.Errorf("close: the card is still composed after the sheet closed: x=%.1f", last)
	}
}

func absFloat(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
