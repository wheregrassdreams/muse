package mainarea

import (
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestContentTopIsTheNoteRhythm pins the arithmetic both bodies share: the
// header is in flow, then the metadata row and its gap. There is no second
// header band and no floating-header subtraction.
func TestContentTopIsTheNoteRhythm(t *testing.T) {
	cases := []struct {
		name  string
		frame MainFrame
		want  float32
	}{
		{
			name:  "header and metadata row",
			frame: MainFrame{HeaderHeight: 44, MetadataHeight: 24},
			want:  44 + 24 + MetadataGap,
		},
		{
			name:  "top inset, metadata row, no header",
			frame: MainFrame{TopInset: 40, MetadataHeight: 24},
			want:  40 + 24 + MetadataGap,
		},
		{
			name:  "header without a metadata row",
			frame: MainFrame{HeaderHeight: 44},
			want:  44,
		},
		{
			name:  "no chrome at all",
			frame: MainFrame{},
			want:  0,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.frame.ContentTop(); math.Abs(float64(got-tc.want)) > 0.01 {
				t.Fatalf("ContentTop = %.2f, want %.2f", got, tc.want)
			}
			if got := tc.frame.MainTop(); got < 0 {
				t.Fatalf("MainTop = %.2f, want a non-negative line", got)
			}
			if got := tc.frame.HeaderBottom(); got < tc.frame.MainTop() {
				t.Fatalf("HeaderBottom = %.2f, before MainTop %.2f", got, tc.frame.MainTop())
			}
		})
	}
}

// TestRenderMainPutsTheHeaderFirst: the header is the frame's first in-flow
// child, the metadata line sits below it, and the body starts below both. The
// old shape put the header above the card or in an overlay; this asserts the
// one shape the note, image and home bodies share.
func TestRenderMainPutsTheHeaderFirst(t *testing.T) {
	frame := MainFrame{HeaderHeight: 44, MetadataHeight: 24}
	var tester *ui.Tester
	tester = ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			RenderMain(frame, MainSlots{
				Header: func() { ui.Box().Label("header").Style(s.Width(s.Fill), s.Height(44)) },
				Metadata: func() {
					ui.Box().Label("metadata").Style(s.Width(s.Fill), s.Height(24))
				},
				Body: func() { ui.Box().Label("body").Style(s.Width(s.Fill), s.Height(s.Fill)) },
			})
		})
	}, 600, 400)
	tester.Frame()

	header, ok := tester.Find("header")
	if !ok {
		t.Fatalf("no header; texts=%q", tester.Texts())
	}
	metadata, ok := tester.Find("metadata")
	if !ok {
		t.Fatalf("no metadata; texts=%q", tester.Texts())
	}
	body, ok := tester.Find("body")
	if !ok {
		t.Fatalf("no body; texts=%q", tester.Texts())
	}
	if header.Y != 0 {
		t.Fatalf("header starts at y=%.2f, want the main area's first line 0", header.Y)
	}
	if metadata.Y < header.Y+44-0.01 {
		t.Fatalf("metadata starts at y=%.2f, inside the %.2f header", metadata.Y, header.H)
	}
	if body.Y < metadata.Y+24-0.01 {
		t.Fatalf("body starts at y=%.2f, above the metadata row's bottom %.2f", body.Y, metadata.Y+24)
	}
}

// TestRenderMainReservesNoHeaderWithoutTheSlot: a body with no header owns the
// whole top; the frame does not reserve an empty strip just because the frame
// value still names one.
func TestRenderMainReservesNoHeaderWithoutTheSlot(t *testing.T) {
	frame := MainFrame{HeaderHeight: 44, MetadataHeight: 24}
	tt := ui.NewTester(func() {
		RenderMain(frame, MainSlots{
			Metadata: func() { ui.Box().Label("metadata").Style(s.Width(s.Fill), s.Height(24)) },
			Body:     func() { ui.Box().Label("body").Style(s.Width(s.Fill), s.Height(s.Fill)) },
		})
	}, 600, 400)
	tt.Frame()
	metadata, _ := tt.Find("metadata")
	body, _ := tt.Find("body")
	if metadata.Y != 0 {
		t.Fatalf("metadata starts at y=%.2f, want 0 without an in-flow header", metadata.Y)
	}
	if body.Y < 24-0.01 {
		t.Fatalf("body starts at y=%.2f, want below the metadata row", body.Y)
	}
}

// TestCanvasFramePaintsNoPaper: the overview is the window's own canvas, so
// the shared frame must not grow a paper card under it.
func TestCanvasFramePaintsNoPaper(t *testing.T) {
	const width, height = 120, 80
	probe := func(render func()) *ui.Tester {
		tt := ui.NewTester(render, width, height)
		tt.Frame()
		return tt
	}
	blank := probe(func() {})
	canvas := probe(func() {
		RenderMain(MainFrame{Canvas: true}, MainSlots{
			Body: func() { ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)) },
		})
	})
	paper := probe(func() {
		RenderMain(MainFrame{}, MainSlots{
			Body: func() { ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)) },
		})
	})
	at := func(tt *ui.Tester) s.Color {
		c := tt.Image().RGBAAt(width/2, height/2)
		return s.RGBA(c.R, c.G, c.B, float32(c.A)/255)
	}
	if got, want := at(canvas), at(blank); got != want {
		t.Fatalf("the canvas frame painted a ground: %+v, want the window's own %+v", got, want)
	}
	if at(paper) == at(blank) {
		t.Fatal("the paper frame painted no ground")
	}
}
