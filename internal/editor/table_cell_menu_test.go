package editor

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/wheregrassdreams/tarn/internal/i18n"
	tabletheme "github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// differingClusters groups the pixels of area that differ from base, so a test
// can count dots on a plate instead of guessing where the painter put them.
func differingClusters(img *image.RGBA, area image.Rectangle, base color.RGBA) []image.Rectangle {
	var out []image.Rectangle
	seen := map[image.Point]bool{}
	inked := func(p image.Point) bool {
		if !p.In(area) {
			return false
		}
		c := img.RGBAAt(p.X, p.Y)
		diff := absDiff(int(c.R)-int(base.R)) + absDiff(int(c.G)-int(base.G)) + absDiff(int(c.B)-int(base.B))
		return diff > 60
	}
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			start := image.Point{X: x, Y: y}
			if seen[start] || !inked(start) {
				continue
			}
			box := image.Rect(x, y, x+1, y+1)
			queue := []image.Point{start}
			seen[start] = true
			for len(queue) > 0 {
				p := queue[len(queue)-1]
				queue = queue[:len(queue)-1]
				box = box.Union(image.Rect(p.X, p.Y, p.X+1, p.Y+1))
				for _, next := range []image.Point{
					{X: p.X - 1, Y: p.Y}, {X: p.X + 1, Y: p.Y},
					{X: p.X, Y: p.Y - 1}, {X: p.X, Y: p.Y + 1},
				} {
					if !seen[next] && inked(next) {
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

func absDiff(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// plateClusterCentres groups clusters by the whole-pixel centre of their axes,
// as subpixel antialiasing can nudge one dot's box but not its place.
func plateClusterCentres(cs []image.Rectangle) (columns, rows map[int]bool) {
	columns, rows = map[int]bool{}, map[int]bool{}
	for _, c := range cs {
		columns[int(math.Round(float64(c.Min.X+c.Max.X)/2))] = true
		rows[int(math.Round(float64(c.Min.Y+c.Max.Y)/2))] = true
	}
	return columns, rows
}

// TestCellMenuDrawsAKebabWhileHandlesKeepTheGrip: the small button at a
// cell's edge opens a menu, so it draws the three dots of a kebab, on the
// same 12×24 plate. A row or column handle still draws the six-dot grip,
// because that one really is a drag handle.
func TestCellMenuDrawsAKebabWhileHandlesKeepTheGrip(t *testing.T) {
	h := newHarness(t, "| A | B |\n| --- | --- |\n| one | two |")
	h.frame()
	menu, ok := h.tt.Find(i18n.EditorTableCellAlignment(2, 1))
	if !ok {
		t.Fatalf("the cell menu is missing; texts=%v", h.tt.Texts())
	}
	if menu.W != 12 || menu.H != 24 {
		t.Fatalf("cell menu plate = %.0f×%.0f, want the 12×24 button", menu.W, menu.H)
	}
	h.tt.Move(menu.X+menu.W/2, menu.Y+menu.H/2)
	h.frame()
	menu, _ = h.tt.Find(i18n.EditorTableCellAlignment(2, 1))
	img := h.tt.Image()
	left, top := int(math.Round(float64(menu.X))), int(math.Round(float64(menu.Y)))
	area := image.Rect(left, top, left+12, top+24).Inset(2)
	wantPlate := tabletheme.MarkdownColors(false).TableControlBackground
	plate := img.RGBAAt(int(math.Round(float64(menu.X+menu.W/2))), top+2)
	if plate != wantPlate {
		t.Fatalf("cell menu plate = %+v, want the table control background %+v", plate, wantPlate)
	}
	dots := differingClusters(img, area, plate)
	if len(dots) != 3 {
		t.Fatalf("cell menu = %d inked clusters, want the kebab's three dots: %+v", len(dots), dots)
	}
	columns, rows := plateClusterCentres(dots)
	if len(columns) != 1 || len(rows) != 3 {
		t.Fatalf("kebab grid = %d columns × %d rows, want 1 × 3: %+v", len(columns), len(rows), dots)
	}

	// A row handle keeps the six-dot grip: its 10×24 plate shows two columns
	// of three dots.
	row, ok := h.tt.Find(i18n.EditorSelectRow(1))
	if !ok {
		t.Fatalf("the first row handle is missing; texts=%v", h.tt.Texts())
	}
	h.tt.Move(row.X+row.W/2, row.Y+row.H/2)
	h.frame()
	row, _ = h.tt.Find(i18n.EditorSelectRow(1))
	img = h.tt.Image()
	cx, cy := row.X+row.W/2, row.Y+row.H/2
	rowPlate := image.Rect(int(math.Round(float64(cx-5))), int(math.Round(float64(cy-12))),
		int(math.Round(float64(cx+5))), int(math.Round(float64(cy+12))))
	rowDots := differingClusters(img, rowPlate, wantPlate)
	if len(rowDots) != 6 {
		t.Fatalf("row handle = %d inked clusters, want the six-dot grip: %+v", len(rowDots), rowDots)
	}
	columns, rows = plateClusterCentres(rowDots)
	if len(columns) != 2 || len(rows) != 3 {
		t.Fatalf("row grip grid = %d columns × %d rows, want 2 × 3: %+v", len(columns), len(rows), rowDots)
	}

	// A column handle does too: three columns of two dots on its 24×10 plate.
	column, ok := h.tt.Find(i18n.EditorSelectColumn(1))
	if !ok {
		t.Fatalf("the first column handle is missing; texts=%v", h.tt.Texts())
	}
	h.tt.Move(column.X+column.W/2, column.Y+column.H/2)
	h.frame()
	column, _ = h.tt.Find(i18n.EditorSelectColumn(1))
	img = h.tt.Image()
	cx, cy = column.X+column.W/2, column.Y+column.H/2
	columnPlate := image.Rect(int(math.Round(float64(cx-12))), int(math.Round(float64(cy-5))),
		int(math.Round(float64(cx+12))), int(math.Round(float64(cy+5))))
	columnDots := differingClusters(img, columnPlate, wantPlate)
	if len(columnDots) != 6 {
		t.Fatalf("column handle = %d inked clusters, want the six-dot grip: %+v", len(columnDots), columnDots)
	}
	columns, rows = plateClusterCentres(columnDots)
	if len(columns) != 3 || len(rows) != 2 {
		t.Fatalf("column grip grid = %d columns × %d rows, want 3 × 2: %+v", len(columns), len(rows), columnDots)
	}
}
