package editor

import (
	"fmt"
	"image"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestExternalMarkGeometryAtThePageType(t *testing.T) {
	w, h, descent := ExternalMarkBox(15)
	if h < 11 || h > 11.5 {
		t.Fatalf("mark height at 15 DIP = %.2f, want 0.75 em", h)
	}
	if gap := w - h; math.Abs(float64(gap-2.7)) > .01 {
		t.Fatalf("mark gap at 15 DIP = %.2f, want 0.18 em", gap)
	}
	if descent <= 1 || descent >= 2 {
		t.Fatalf("mark descent at 15 DIP = %.2f, want the x-height centre below the baseline", descent)
	}
	// The icon carries Lucide's 2.0 stroke in its 24 units; at the mark's
	// optical size that is a little over a DIP.
	icon := externalMarkGlyphRect(ui.Rect{X: 0, Y: 0, W: h, H: h})
	if got := externalMarkStroke * icon.W / externalMarkViewBox; got < 1.05 || got > 1.2 {
		t.Fatalf("mark stroke at 15 DIP = %.2f, want the Lucide 2.0 stroke near one pixel", got)
	}
}

func TestExternalMarkBoxKeepsTheMarkSideAtBlockEnd(t *testing.T) {
	mark := float32(11.25)
	descent := float32(1.65)
	for _, tc := range []struct {
		name string
		r    ui.Rect
		want ui.Rect
	}{
		{
			name: "followed by text",
			r:    ui.Rect{X: 100, Y: 40, W: mark + 2.7, H: mark + descent},
			want: ui.Rect{X: 102.7, Y: 41.65, W: mark, H: mark},
		},
		{
			// The object is the gap alone; the mark hangs past it into the
			// margin at its full size rather than shrinking to the gap.
			name: "block end",
			r:    ui.Rect{X: 100, Y: 40, W: 2.7, H: mark + descent},
			want: ui.Rect{X: 102.7, Y: 41.65, W: mark, H: mark},
		},
	} {
		got, ok := externalMarkBox(tc.r, descent)
		if !ok {
			t.Fatalf("%s: no box", tc.name)
		}
		if math.Abs(float64(got.X-tc.want.X)) > .01 || math.Abs(float64(got.Y-tc.want.Y)) > .01 ||
			math.Abs(float64(got.W-tc.want.W)) > .01 || math.Abs(float64(got.H-tc.want.H)) > .01 {
			t.Fatalf("%s: mark box = %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func TestExternalMarkGlyphRectHoldsTheInkInItsBox(t *testing.T) {
	box := ui.Rect{X: 100, Y: 40, W: 11.25, H: 11.25}
	got := externalMarkGlyphRect(box)
	// 24 units of viewBox over the 20 the stroke covers: 13.5 DIP, two units
	// before the ink on each side.
	if math.Abs(float64(got.W-13.5)) > .01 || math.Abs(float64(got.X-98.875)) > .01 ||
		math.Abs(float64(got.Y-38.875)) > .01 {
		t.Fatalf("glyph rect = %+v, want a 13.5 DIP box two units before the ink", got)
	}
}

// TestExternalMarkPathHasThreeSubpaths reads the path the painter parses. The
// glyph is several subpaths — the arrow's corner, the diagonal and the box —
// so a single polyline is wrong by construction, and the diagonal must start
// from the relative moveto's resolved point (10,14), not on the box's top edge.
func TestExternalMarkPathHasThreeSubpaths(t *testing.T) {
	subpaths := markPathSubpaths(externalMarkPath)
	if len(subpaths) != 3 {
		t.Fatalf("subpaths = %d (%v), want the arrow's corner, the diagonal and the box", len(subpaths), subpaths)
	}
	want := [][][2]float32{
		{{15, 3}, {21, 3}, {21, 9}},
		{{10, 14}, {21, 3}},
		{{18, 13}, {18, 19}, {16, 21}, {5, 21}, {3, 19}, {3, 8}, {5, 6}, {11, 6}},
	}
	for i := range want {
		if len(subpaths[i]) != len(want[i]) {
			t.Fatalf("subpath %d = %v, want %v", i, subpaths[i], want[i])
		}
		for j := range want[i] {
			if math.Abs(float64(subpaths[i][j][0]-want[i][j][0])) > .001 ||
				math.Abs(float64(subpaths[i][j][1]-want[i][j][1])) > .001 {
				t.Fatalf("subpath %d point %d = %v, want %v", i, j, subpaths[i][j], want[i][j])
			}
		}
	}
	// The box reaches its own corners: the rounded ones end at these tangent
	// points, and the open top-right runs from (18,13) to (11,6).
	box := subpaths[2]
	has := func(x, y float32) bool {
		for _, p := range box {
			if p[0] == x && p[1] == y {
				return true
			}
		}
		return false
	}
	for _, corner := range [][2]float32{{18, 13}, {18, 19}, {16, 21}, {5, 21}, {3, 19}, {3, 8}, {5, 6}, {11, 6}} {
		if !has(corner[0], corner[1]) {
			t.Fatalf("box misses the corner point %v in %v", corner, box)
		}
	}
}

// TestExternalMarkRendersItsClosedBoxAndArrow draws a 15 DIP paragraph at 4x
// and looks at the mark's pixels: every side of the box carries ink, the box
// stays open at its top-right, the arrow leaves through it, and the middle is
// a hole. The block-end case is the one that used to collapse to a dot.
func TestExternalMarkRendersItsClosedBoxAndArrow(t *testing.T) {
	const scale = 4
	for _, tc := range []struct {
		name string
		src  string
	}{
		{"followed by text", "前 外部 [链接](https://example.test) 后文\n"},
		{"block end", "前 外部 [链接](https://example.test)\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.src)
			opts := h.e.Options()
			opts.FontSize = 15
			h.e.SetOptions(opts)
			h.tt.SetDark(true)
			h.tt.SetSize(400, 80)
			h.tt.SetScale(scale)
			h.caretAt(0)
			h.frame()
			h.frame()

			l := h.e.leaves[0]
			var obj ui.TextObject
			descent := float32(0)
			found := false
			for _, o := range l.view.layout.Objects() {
				for _, p := range l.view.disp.pieces {
					if p.obj != nil && p.obj.linkMark && p.d0 == o.Index {
						obj, descent, found = o, p.obj.descent, true
					}
				}
			}
			if !found {
				t.Fatal("no external mark object in the line")
			}
			obj.Rect.X += l.x + l.view.tx
			obj.Rect.Y += l.y + l.view.ty
			box, ok := externalMarkBox(obj.Rect, descent)
			if !ok {
				t.Fatalf("mark box out of %+v", obj.Rect)
			}
			if math.Abs(float64(box.W-11.25)) > .01 {
				t.Fatalf("mark side = %.2f DIP, want 0.75 em at 15 DIP", box.W)
			}

			img := h.tt.Image()
			bg := img.RGBAAt(int(4*scale), int(4*scale))
			unit := box.W / externalMarkInkSpan
			glyph := externalMarkGlyphRect(box)
			// inkAt looks at path coordinates: the icon is snapped to the
			// device grid, so a stroke centre may land within a pixel or two
			// of where the geometry puts it.
			inkAt := func(u, v float32, tolerance int) bool {
				x := int((glyph.X + u*unit) * scale)
				y := int((glyph.Y + v*unit) * scale)
				for dy := -tolerance; dy <= tolerance; dy++ {
					for dx := -tolerance; dx <= tolerance; dx++ {
						at := image.Pt(x+dx, y+dy)
						if !at.In(img.Bounds()) {
							continue
						}
						c := img.RGBAAt(at.X, at.Y)
						if c.R != bg.R || c.G != bg.G || c.B != bg.B {
							return true
						}
					}
				}
				return false
			}
			for _, side := range []struct {
				name string
				u, v float32
			}{
				{"left side of the box", 3, 12},
				{"bottom of the box", 10, 21},
				{"right side of the box", 18, 16},
				{"top of the box", 8, 6},
				{"arrow's corner", 18, 3},
				{"arrow's tip", 21, 3},
				{"arrow's shaft", 15.5, 8.5},
			} {
				if !inkAt(side.u, side.v, 3) {
					t.Errorf("%s at (%v,%v) has no ink", side.name, side.u, side.v)
				}
			}
			if inkAt(8, 11, 1) {
				t.Error("the box's middle is filled: the box did not close around a hole")
			}
			if inkAt(14, 6, 1) {
				t.Error("the mark's top-right is filled: the box has no opening for the arrow")
			}
		})
	}
}

func TestExternalMarkHangsOnlyAtBlockEnd(t *testing.T) {
	for _, tc := range []struct {
		src       string
		wantWidth float32
		name      string
	}{
		{"[link](https://example.test)\n\nend", ExternalMarkGap(15), "block end"},
		{"[link](https://example.test) tail\n\nend", 15*0.18 + 15*0.75, "followed by text"},
	} {
		h := newHarness(t, tc.src)
		h.caretAt(len(tc.src))
		opts := h.e.Options()
		opts.FontSize = 15
		h.e.SetOptions(opts)
		h.frame()
		l := h.e.leaves[0]
		var mark *piece
		for i := range l.view.disp.pieces {
			if l.view.disp.pieces[i].obj != nil && l.view.disp.pieces[i].obj.linkMark {
				mark = &l.view.disp.pieces[i]
				break
			}
		}
		if mark == nil {
			t.Fatalf("%s: no external mark", tc.name)
		}
		if math.Abs(float64(mark.span.ObjectWidth-tc.wantWidth)) > .01 {
			t.Fatalf("%s: mark advance = %.2f, want %.2f", tc.name, mark.span.ObjectWidth, tc.wantWidth)
		}
	}
}

// markPathSubpaths reads the subpaths of SVG path data of the commands Lucide
// uses: M/m, L/l, H/h, V/v, A/a and Z/z. An arc contributes its endpoint, the
// corner it rounds; the painter draws the arcs themselves with ui's SVG
// parser.
func markPathSubpaths(d string) [][][2]float32 {
	var (
		subpaths [][][2]float32
		cur      [][2]float32
		x, y     float32
		sx, sy   float32
	)
	flush := func() {
		if len(cur) > 0 {
			subpaths = append(subpaths, cur)
			cur = nil
		}
	}
	add := func(px, py float32) {
		x, y = px, py
		cur = append(cur, [2]float32{px, py})
	}
	i, n := 0, len(d)
	skip := func() {
		for i < n && (d[i] == ' ' || d[i] == ',' || d[i] == '\t' || d[i] == '\n') {
			i++
		}
	}
	num := func() float32 {
		skip()
		start := i
		if i < n && (d[i] == '-' || d[i] == '+') {
			i++
		}
		for i < n && (d[i] >= '0' && d[i] <= '9' || d[i] == '.') {
			i++
		}
		var v float64
		if _, err := fmt.Sscanf(d[start:i], "%f", &v); err != nil {
			panic("bad path number at " + d[start:i])
		}
		return float32(v)
	}
	for {
		skip()
		if i >= n {
			break
		}
		cmd := d[i]
		i++
		switch cmd {
		case 'M', 'm':
			px, py := num(), num()
			flush()
			if cmd == 'm' {
				px, py = px+x, py+y
			}
			sx, sy = px, py
			add(px, py)
		case 'L', 'l':
			px, py := num(), num()
			if cmd == 'l' {
				px, py = px+x, py+y
			}
			add(px, py)
		case 'H', 'h':
			px := num()
			if cmd == 'h' {
				px += x
			}
			add(px, y)
		case 'V', 'v':
			py := num()
			if cmd == 'v' {
				py += y
			}
			add(x, py)
		case 'A', 'a':
			num() // rx
			num() // ry
			num() // x-axis rotation
			num() // large-arc flag
			num() // sweep flag
			px, py := num(), num()
			if cmd == 'a' {
				px, py = px+x, py+y
			}
			add(px, py)
		case 'Z', 'z':
			add(sx, sy)
			flush()
		default:
			panic("unsupported path command " + string(cmd))
		}
	}
	flush()
	return subpaths
}
