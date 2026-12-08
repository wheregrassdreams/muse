package tableui

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
	tablemodel "github.com/wheregrassdreams/muse-editor/markdown/table"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/dragghost"
)

// previewFrame is one table at a fixed origin: four cells across, three rows
// down, inside a viewport with room for every handle.
func previewFrame(drag *DragPreview) Frame {
	return Frame{
		ScopeID: 1,
		Tables: []Table{{
			LineStart:  3,
			Bounds:     Rect{X: 40, Y: 40, W: 400, H: 120},
			Viewport:   Rect{W: 400, H: 120},
			Columns:    []float32{0, 100, 200, 300, 400},
			Rows:       []float32{0, 40, 80, 120},
			CellCounts: []int{4, 4, 4},
		}},
		Drag: drag,
	}
}

// previewViewport is where the table's editor canvas starts, in window DIPs.
var previewViewport = ui.Rect{X: 100, Y: 100, W: 600, H: 400}

// renderPreview draws one table frame at scale 1 and returns its image. The
// move callback runs the pointer before the measured frame, so a handle can
// hover exactly as it does in the editor.
func renderPreview(t *testing.T, frame Frame, move func(*ui.Tester)) *image.RGBA {
	t.Helper()
	theme := ui.LightTheme()
	component := New(&testHost{frame: frame})
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, theme).Fill().Background(theme.Background).Children(func() {
			component.SelectionHandles(c, previewViewport, ui.Point{X: 90, Y: 60}, frame, 16, theme.Accent, false)
		})
	}, 1000, 600)
	tt.SetScale(1)
	if move != nil {
		move(tt)
		tt.Frame()
	}
	return tt.Image()
}

// gripClusters groups the dark pixels inside r, so the test counts dots rather
// than guessing where the painter put them. The plate is light enough to stay
// out of the count.
func gripClusters(img *image.RGBA, r image.Rectangle) []image.Rectangle {
	var out []image.Rectangle
	seen := map[image.Point]bool{}
	dark := func(p image.Point) bool {
		if !p.In(r) {
			return false
		}
		c := img.RGBAAt(p.X, p.Y)
		return c.R < 200 && c.G < 200 && c.B < 200
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			start := image.Point{X: x, Y: y}
			if seen[start] || !dark(start) {
				continue
			}
			box := image.Rect(x, y, x+1, y+1)
			queue := []image.Point{start}
			seen[start] = true
			for len(queue) > 0 {
				p := queue[len(queue)-1]
				queue = queue[:len(queue)-1]
				box = box.Union(image.Rect(p.X, p.Y, p.X+1, p.Y+1))
				for _, next := range []image.Point{{p.X - 1, p.Y}, {p.X + 1, p.Y}, {p.X, p.Y - 1}, {p.X, p.Y + 1}} {
					if !seen[next] && dark(next) {
						seen[next] = true
						queue = append(queue, next)
					}
				}
			}
			out = append(out, box)
		}
	}
	return out
}

// lightClusters groups the bright pixels inside r: the handle's plate is the
// accent colour now, so its dots are the light marks on it. The dots are
// white but only 2 DIP across and round, so antialiasing leaves no pixel at
// full ink: over the accent plate (37,99,235) the lightest dot pixel measures
// about (193,210,249). The cutoff sits under that and far over the plate, so
// each dot still counts as one 2×2 mark — a >200 cutoff can never match and
// counted zero dots.
func lightClusters(img *image.RGBA, r image.Rectangle) []image.Rectangle {
	var out []image.Rectangle
	seen := map[image.Point]bool{}
	light := func(p image.Point) bool {
		if !p.In(r) {
			return false
		}
		c := img.RGBAAt(p.X, p.Y)
		return c.R > 190 && c.G > 190 && c.B > 190
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			start := image.Point{X: x, Y: y}
			if seen[start] || !light(start) {
				continue
			}
			box := image.Rect(x, y, x+1, y+1)
			queue := []image.Point{start}
			seen[start] = true
			for len(queue) > 0 {
				p := queue[len(queue)-1]
				queue = queue[:len(queue)-1]
				box = box.Union(image.Rect(p.X, p.Y, p.X+1, p.Y+1))
				for _, next := range []image.Point{{p.X - 1, p.Y}, {p.X + 1, p.Y}, {p.X, p.Y - 1}, {p.X, p.Y + 1}} {
					if !seen[next] && light(next) {
						seen[next] = true
						queue = append(queue, next)
					}
				}
			}
			out = append(out, box)
		}
	}
	return out
}

func TestHoveredRowHandleDrawsTheSixDotGrip(t *testing.T) {
	// The first row handle's plate is cx-5..cx+5, cy-12..cy+12, and the
	// handle now sits on the table's own edge: cx is 140 and cy is 160, so the
	// plate is 135,148..145,172.
	plate := image.Rect(135, 148, 145, 172)
	img := renderPreview(t, previewFrame(nil), func(tt *ui.Tester) {
		tt.Move(140, 160)
	})
	cs := lightClusters(img, plate.Inset(2))
	if len(cs) != 6 {
		t.Fatalf("hovered row handle = %d dots, want the six-dot grip: %+v", len(cs), cs)
	}
	columns, rows := map[int]bool{}, map[int]bool{}
	for _, box := range cs {
		if box.Dx() != 2 || box.Dy() != 2 {
			t.Fatalf("dot = %dx%d DIP, want 2x2: %+v", box.Dx(), box.Dy(), box)
		}
		columns[int(math.Round(float64(box.Min.X+box.Max.X)/2))] = true
		rows[int(math.Round(float64(box.Min.Y+box.Max.Y)/2))] = true
	}
	if len(columns) != 2 || len(rows) != 3 {
		t.Fatalf("grip grid = %d columns × %d rows, want 2 × 3: %+v", len(columns), len(rows), cs)
	}
}

func TestHandleDragGapDrawsTheTwoDIPInsertionBar(t *testing.T) {
	accent := ui.LightTheme().Accent
	// The row gap band keeps its old 4 DIP bounds, so the 2 DIP bar centres
	// on row edge y=260: rows 259 and 260.
	img := renderPreview(t, previewFrame(&DragPreview{
		LineStart: 3, Axis: tablemodel.Rows, First: 0, Last: 0, Index: 0,
		Gap: 3, Position: 100, Moving: true,
	}), nil)
	if got := accentCountY(img, 300, 250, 270); got != 2 {
		t.Fatalf("row gap bar = %d DIP thick, want 2", got)
	}
	if got := img.RGBAAt(300, 259); !sameRGBA(got, accent) {
		t.Fatalf("row gap bar colour = %+v, want the theme accent %+v", got, accent)
	}
	if got := horizontalSpan(img, 259, 130, 550); got < 400 || got > 402 {
		t.Fatalf("row gap bar spans %d DIP, want the table's 400 DIP viewport", got)
	}

	// The column gap keeps its old 4 DIP band too, so the bar centres on
	// column edge x=340: columns 339 and 340.
	img = renderPreview(t, previewFrame(&DragPreview{
		LineStart: 3, Axis: tablemodel.Columns, First: 0, Last: 0, Index: 0,
		Gap: 2, Position: 100, Moving: true,
	}), nil)
	if got := accentCountX(img, 200, 330, 350); got != 2 {
		t.Fatalf("column gap bar = %d DIP thick, want 2", got)
	}
	if got := img.RGBAAt(339, 200); !sameRGBA(got, accent) {
		t.Fatalf("column gap bar colour = %+v, want the theme accent %+v", got, accent)
	}
	if got := verticalSpan(img, 339, 130, 270); got < 120 || got > 122 {
		t.Fatalf("column gap bar spans %d DIP, want the table's 120 DIP height", got)
	}
}

// bandGhostOrigin places one band's ghost exactly as the component does: the
// document pointer through ToWin, the press's grab negated, and the framework's
// placement. It is a test seam for the rule, not a second implementation.
func bandGhostOrigin(viewport ui.Rect, pointer Point, item Table, drag DragPreview, scrollY float32) (gx, gy float32) {
	grabX, grabY := handleGhostOffsetX, handleGhostOffsetY
	if dx, dy, ok := dragGrabOffset(item, drag); ok {
		grabX, grabY = dx, dy
	}
	p := dragghost.ToWin(dragghost.DocPoint{X: viewport.X + pointer.X, Y: viewport.Y + pointer.Y}, scrollY)
	box := dragghost.Carried{Box: ui.Rect{W: drag.GhostW, H: drag.GhostH}}.
		Place(p, dragghost.Point{X: -grabX, Y: -grabY}, viewport, dragghost.PolicyFor(dragghost.TableBand))
	return box.X, box.Y
}

// accentCountY counts the accent pixels across y at x, which is the bar's
// thickness when a horizontal bar crosses the line.
func accentCountY(img *image.RGBA, x, y0, y1 int) int {
	n := 0
	for y := y0; y <= y1; y++ {
		if isAccent(img.RGBAAt(x, y)) {
			n++
		}
	}
	return n
}

// accentCountX counts the accent pixels across x at y, for a vertical bar.
func accentCountX(img *image.RGBA, y, x0, x1 int) int {
	n := 0
	for x := x0; x <= x1; x++ {
		if isAccent(img.RGBAAt(x, y)) {
			n++
		}
	}
	return n
}

// horizontalSpan measures an accent run along x at y.
func horizontalSpan(img *image.RGBA, y, x0, x1 int) int {
	first, last := -1, -1
	for x := x0; x <= x1; x++ {
		if isAccent(img.RGBAAt(x, y)) {
			if first < 0 {
				first = x
			}
			last = x
		}
	}
	if first < 0 {
		return 0
	}
	return last - first + 1
}

// verticalSpan measures an accent run along y at x.
func verticalSpan(img *image.RGBA, x, y0, y1 int) int {
	first, last := -1, -1
	for y := y0; y <= y1; y++ {
		if isAccent(img.RGBAAt(x, y)) {
			if first < 0 {
				first = y
			}
			last = y
		}
	}
	if first < 0 {
		return 0
	}
	return last - first + 1
}

// isAccent tells the blue insertion bar from the table's grey controls. A
// half-transparent accent painted over the page is too pale for it; the bar
// itself is the full accent.
func isAccent(c color.RGBA) bool {
	return c.R < 100 && c.B > 180
}

// sameRGBA compares an image pixel with a theme colour.
func sameRGBA(pixel color.RGBA, c ui.Color) bool {
	return pixel.R == c.R && pixel.G == c.G && pixel.B == c.B && pixel.A == c.A
}

// TestDraggedGhostOriginFollowsThePointerAtEveryBandSize pins the band
// ghost's rule: it is the table's structure under the hand, so its origin is
// the pointer's window position plus the grab offset, at any scroll and any
// band size, and it may overflow the viewport and the page. An earlier version
// kept the old inset clamp whenever the band fit the viewport, which pinned a
// tall column to viewport.H-ghostH-8 — up to 339 DIP from the pointer — and
// read as the ghost coming off the hand. The table's block ghost already lets
// a table overflow, and a band follows the same rule; the fits-clamp assertion
// is therefore revoked, not relaxed. The origin itself is now decided by
// dragghost.Carried.Place, the same placement a block's ghost uses.
func TestDraggedGhostOriginFollowsThePointerAtEveryBandSize(t *testing.T) {
	item := boundaryFrame()
	// The editor's page height, in window space: 700 DIP, as in the report.
	viewport := ui.Rect{X: 100, Y: 0, W: 600, H: 700}

	// A whole column of a 13-row table: 445.12 DIP tall, so it fits the
	// viewport but not under a pointer at 586 or 386 — exactly the shape the
	// fits-clamp used to pin at 246.88.
	tall := DragPreview{
		LineStart: 3, Axis: tablemodel.Columns, First: 0, Last: 0,
		GhostW: 273.33, GhostH: 445.12, StartX: 140, StartY: 40, Moving: true,
	}
	for _, tc := range []struct {
		name              string
		scrollY, pointerY float32
	}{
		{"tall band, scroll 0", 0, 586},
		{"tall band, scroll 200", 200, 386},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The pointer arrives in document space: the window point plus
			// the scroll, less the page's own top.
			pointer := Point{X: 300, Y: tc.pointerY + tc.scrollY - viewport.Y}
			gx, gy := bandGhostOrigin(viewport, pointer, item, tall, tc.scrollY)
			// grabY is 0: the press was at the band's top edge.
			if math.Abs(float64(gy-tc.pointerY)) > 0.5 {
				t.Fatalf("tall column ghost gy = %v, want the pointer's window y %v (scroll %v); the old clamp said %v",
					gy, tc.pointerY, tc.scrollY, viewport.Y+viewport.H-tall.GhostH-8)
			}
			if gx != 300 {
				t.Fatalf("tall column ghost gx = %v, want 300", gx)
			}
			if gy+tall.GhostH <= viewport.Y+viewport.H {
				t.Fatalf("tall column ghost bottom = %v, want it allowed past the viewport bottom %v",
					gy+tall.GhostH, viewport.Y+viewport.H)
			}
		})
	}

	// A small band near the page's bottom edge follows too: the old clamp
	// pulled it up to 589.28 so its bottom stayed in the viewport.
	small := DragPreview{
		LineStart: 3, Axis: tablemodel.Columns, First: 0, Last: 0,
		GhostW: 100, GhostH: 102.72, StartX: 140, StartY: 40, Moving: true,
	}
	gx, gy := bandGhostOrigin(viewport, Point{X: 300, Y: 600}, item, small, 0)
	if math.Abs(float64(gy-600)) > 0.5 || gx != 300 {
		t.Fatalf("small column ghost origin = (%v,%v), want (300,600): the pointer's own place", gx, gy)
	}

	// The row mirror: a band wider than the viewport keeps following the
	// pointer instead of sitting at the viewport's left edge.
	row := DragPreview{
		LineStart: 3, Axis: tablemodel.Rows, First: 0, Last: 0,
		GhostW: 900, GhostH: 40, StartX: 40, StartY: 80, Moving: true,
	}
	gx, gy = bandGhostOrigin(viewport, Point{X: 700, Y: 250}, item, row, 0)
	if gx != 800 {
		t.Fatalf("wide row ghost gx = %v, want the pointer's own x 800 (grab 0)", gx)
	}
	if math.Abs(float64(gy-210)) > 0.5 {
		t.Fatalf("wide row ghost gy = %v, want the pointer's 250 less its grab y 40", gy)
	}
	if gx+row.GhostW <= viewport.X+viewport.W {
		t.Fatalf("wide row ghost right = %v, want it allowed past the viewport right %v",
			gx+row.GhostW, viewport.X+viewport.W)
	}
}
