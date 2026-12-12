package tablepreview

import (
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	tablemodel "github.com/wheregrassdreams/muse-editor/markdown/table"

	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

func invariantSnapshot() TableSnapshot {
	return TableSnapshot{
		Cells: [][]string{
			{"Name", "Kind", "Attribution / source"},
			{"a very long cell that must wrap inside its own column without crossing any border",
				"日本語のテキストはここで折り返します",
				"https://example.test/a/very/long/path?with=query&and=more"},
			{"", "", ""},
			{"ragged row"},
		},
		Alignments: []tablemodel.Alignment{tablemodel.AlignmentLeft, tablemodel.AlignmentCenter, tablemodel.AlignmentRight},
		HeaderRows: 1,
	}
}

func measuredWidth(t *testing.T, text string, weight int) float32 {
	t.Helper()
	// TODO(mygo 1.0): ui.ShapeRichText takes style attributes in place of a ui.Font in 1.0: s.Of(s.Font(family), s.FontSize(size), s.FontWeight(weight), s.Italic(…), s.FontFeatures(…), s.LineHeight(…))
	w, _ := ui.ShapeRichText([]ui.Span{{Text: text}}, testFont().ui(weight), 0).Size()
	return w
}

// TestTableRunsStayInsideTheirCells is the structural guard against the two
// renderer faults a user sees at once: a run laid out at the wrong origin and
// a line allowed past its column. Every run's box, and the text it draws, must
// sit inside its own cell's content rectangle, and no run may cross a column
// edge.
func TestTableRunsStayInsideTheirCells(t *testing.T) {
	snapshot := invariantSnapshot()
	lay := newTableLayout(snapshot, testFont())
	if len(lay.cells) != snapshot.Rows()*snapshot.Columns() {
		t.Fatalf("cells = %d, want %d", len(lay.cells), snapshot.Rows()*snapshot.Columns())
	}
	run := 0
	for _, cell := range lay.cells {
		if cell.textRect.W <= 0 || cell.textRect.H <= 0 {
			t.Fatalf("cell %d/%d has an empty text rect %+v", cell.row, cell.col, cell.textRect)
		}
		if !nearly(cell.textRect.X, lay.colX[cell.col]+lay.padX) ||
			!nearly(cell.textRect.Y, lay.rowY[cell.row]+lay.padY) {
			t.Fatalf("cell %d/%d text box %+v, want the column/row padding", cell.row, cell.col, cell.textRect)
		}
		if !nearly(cell.lines[0].rect.Y, cell.textRect.Y) {
			t.Fatalf("cell %d/%d first line at y %v, want the cell padding %v", cell.row, cell.col, cell.lines[0].rect.Y, cell.textRect.Y)
		}
		for _, line := range cell.lines {
			if run >= len(lay.layer.Runs) {
				t.Fatal("more lines than runs")
			}
			r := lay.layer.Runs[run]
			if r.Row != cell.row+1 || r.Cell != cell.col+1 {
				t.Fatalf("run %d belongs to %d/%d, want %d/%d", run, r.Row, r.Cell, cell.row+1, cell.col+1)
			}
			if line.rect.X < cell.textRect.X-1 || line.rect.Y < cell.textRect.Y-1 {
				t.Fatalf("cell %d/%d line %q starts outside its box: line %+v cell %+v", cell.row, cell.col, line.draw, line.rect, cell.textRect)
			}
			if line.rect.X+line.rect.W > cell.textRect.X+cell.textRect.W+1 {
				t.Fatalf("cell %d/%d line %q overflows its column: right %v > %v", cell.row, cell.col, line.draw, line.rect.X+line.rect.W, cell.textRect.X+cell.textRect.W)
			}
			if line.rect.Y+line.rect.H > cell.textRect.Y+cell.textRect.H+1 {
				t.Fatalf("cell %d/%d line %q overflows its row: bottom %v > %v", cell.row, cell.col, line.draw, line.rect.Y+line.rect.H, cell.textRect.Y+cell.textRect.H)
			}
			if w := measuredWidth(t, line.draw, cell.weight); w > cell.textRect.W+1 {
				t.Fatalf("cell %d/%d line %q measures %v, wider than its %v column", cell.row, cell.col, line.draw, w, cell.textRect.W)
			}
			for c := 1; c < len(lay.colX)-1; c++ {
				edge := lay.colX[c]
				if line.rect.X < edge-1 && line.rect.X+line.rect.W > edge+1 {
					t.Fatalf("line %q crosses the column edge at %v: %+v", line.draw, edge, line.rect)
				}
			}
			run++
		}
	}
	if run != len(lay.layer.Runs) {
		t.Fatalf("runs = %d, lines = %d", len(lay.layer.Runs), run)
	}
}

type drawnLine struct {
	row, col int
	text     string
	rect     ui.Rect
}

func TestEachCellIsDrawnOnce(t *testing.T) {
	lay := newTableLayout(invariantSnapshot(), testFont())
	var drawn []drawnLine
	lay.paintLine = func(cell tableCell, line cellLine, painted ui.Rect) {
		drawn = append(drawn, drawnLine{row: cell.row, col: cell.col, text: line.draw, rect: painted})
	}

	want := 0
	for _, cell := range lay.cells {
		want += len(cell.lines)
	}
	for _, zoom := range []float32{1, 2} {
		tt := ui.NewTester(func() {
			// A frame may paint more than once while it settles; this test
			// asks what one paint emits, so the record starts with each paint.
			c := ui.Current()
			drawn = nil
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
				lay.draw(p, ui.Rect{X: 20, Y: 20, W: lay.width * zoom, H: lay.height * zoom}, zoom, c.Theme())
			})
		}, 1100, 700)
		tt.SetDark(false)
		tt.Frame()
		tt.Frame()

		if len(drawn) != want {
			t.Fatalf("zoom %v: renderer emitted %d lines, layout holds %d", zoom, len(drawn), want)
		}
		counts := map[[3]int]int{}
		// Key by cell and line box: a duplicated draw of the header row would
		// repeat the same cell/line rectangle, and a stray second header in
		// the body would add a cell outside the snapshot.
		for _, line := range drawn {
			key := [3]int{line.row, line.col, int(line.rect.Y*100 + line.rect.X)}
			counts[key]++
		}
		// The painted box is the line's own content-local box at this zoom,
		// offset by the content origin: a renderer that forgets a cell's
		// text origin (the overlap a user sees) fails here rather than in a
		// screenshot review. Emission order is row, column, line, the same
		// order as the layout, so the two lists pair up.
		expected := 0
		for _, cell := range lay.cells {
			for _, line := range cell.lines {
				got := drawn[expected]
				want := ui.Rect{
					X: 20 + line.rect.X*zoom, Y: 20 + line.rect.Y*zoom,
					W: line.rect.W * zoom, H: line.rect.H * zoom,
				}
				if got.row != cell.row || got.col != cell.col || !nearly(got.rect.X, want.X) || !nearly(got.rect.Y, want.Y) ||
					!nearly(got.rect.W, want.W) || !nearly(got.rect.H, want.H) {
					t.Fatalf("zoom %v: cell %d/%d line %q painted at %+v, want %+v at its own origin",
						zoom, cell.row, cell.col, line.draw, got.rect, want)
				}
				expected++
			}
		}
		for key, n := range counts {
			if n != 1 {
				t.Fatalf("zoom %v: cell %d/%d line at key %v drawn %d times, want once", zoom, key[0], key[1], key, n)
			}
		}
		// Within one cell, lines stack in one column and never share a
		// baseline.
		for _, cell := range lay.cells {
			var ys []float32
			for _, line := range drawn {
				if line.row != cell.row || line.col != cell.col {
					continue
				}
				ys = append(ys, line.rect.Y)
			}
			for i := 1; i < len(ys); i++ {
				if ys[i] < ys[i-1]+lay.lineHeight-0.01 {
					t.Fatalf("zoom %v: cell %d/%d lines overlap: y %v then %v", zoom, cell.row, cell.col, ys[i-1], ys[i])
				}
			}
		}
		// Exactly one header row, at the top.
		headerRows := map[int]bool{}
		for _, line := range drawn {
			if line.rect.Y >= 20+(lay.rowY[1]-0.01)*zoom {
				continue
			}
			headerRows[line.row] = true
		}
		if len(headerRows) != 1 || !headerRows[0] {
			t.Fatalf("zoom %v: header ink spans rows %v, want only row 0", zoom, headerRows)
		}
	}
}

func TestRenderedGridMatchesSnapshot(t *testing.T) {
	snapshot := invariantSnapshot()
	lay := newTableLayout(snapshot, testFont())
	if len(lay.rows) != snapshot.Rows() {
		t.Fatalf("rows = %d, want %d", len(lay.rows), snapshot.Rows())
	}
	if len(lay.columns) != snapshot.Columns() {
		t.Fatalf("columns = %d, want %d", len(lay.columns), snapshot.Columns())
	}
	total := float32(0)
	for _, h := range lay.rows {
		total += h
	}
	if !nearly(lay.height, total) {
		t.Fatalf("table height = %v, sum of rows %v", lay.height, total)
	}
	if lay.rowY[len(lay.rowY)-1] != lay.height || len(lay.rowY) != len(lay.rows)+1 {
		t.Fatalf("row edges %v do not close the table", lay.rowY)
	}
	// The ragged last row is padded with empty cells, never extra rows.
	for c := 1; c < snapshot.Columns(); c++ {
		cell := lay.cells[(snapshot.Rows()-1)*snapshot.Columns()+c]
		if cell.row != snapshot.Rows()-1 || cell.col != c || cell.text != "" {
			t.Fatalf("ragged row cell %d/%d = %+v, want an empty padded cell", cell.row, cell.col, cell)
		}
	}
	if len(lay.cells) != snapshot.Rows()*snapshot.Columns() {
		t.Fatalf("cells = %d, want %d", len(lay.cells), snapshot.Rows()*snapshot.Columns())
	}
}

func TestWrappedTextRespectsColumnWidth(t *testing.T) {
	long := strings.Repeat("long unbroken text with spaces ", 20)
	lay := newTableLayout(TableSnapshot{
		Cells: [][]string{
			{"Header", "日本語のとても長いテキストがここにあります"},
			{long, "https://example.test/" + strings.Repeat("segment/", 30)},
		},
		HeaderRows: 1,
	}, testFont())
	var single float32 = 15 * 1.5
	for _, cell := range lay.cells {
		if cell.row != 1 {
			continue
		}
		if len(cell.lines) < 2 {
			t.Fatalf("cell %d/%d holds %d line(s), want wrapping", cell.row, cell.col, len(cell.lines))
		}
		for _, line := range cell.lines {
			if line.rect.W > cell.textRect.W+1 {
				t.Fatalf("wrapped line %q = %v wide, column text box %v", line.draw, line.rect.W, cell.textRect.W)
			}
			if measuredWidth(t, line.draw, cell.weight) > cell.textRect.W+1 {
				t.Fatalf("wrapped line %q measures wider than its column", line.draw)
			}
		}
	}
	if lay.rows[1] <= single+2*lay.padY+1 {
		t.Fatalf("wrapped body row = %v, want it taller than one line %v", lay.rows[1], single+2*lay.padY)
	}
}

func TestOpaquePlateCoversTheTableInBothThemes(t *testing.T) {
	for _, dark := range []bool{false, true} {
		tt, content, _ := renderTable(t, invariantSnapshot())
		tt.SetDark(dark)
		tt.Frame()
		model := content.previewModel()
		plateRect, plate, ok := model.PlateRect(tableWindowW, tableWindowH)
		if !ok {
			t.Fatal("no plate")
		}
		frame := model.Frame(tableWindowW, tableWindowH)
		want := ui.Rect{
			X: frame.Rect.X - plate.PadX*frame.Scale, Y: frame.Rect.Y - plate.PadY*frame.Scale,
			W: frame.Rect.W + 2*plate.PadX*frame.Scale, H: frame.Rect.H + 2*plate.PadY*frame.Scale,
		}
		if !nearly(plateRect.X, want.X) || !nearly(plateRect.Y, want.Y) || !nearly(plateRect.W, want.W) || !nearly(plateRect.H, want.H) {
			t.Fatalf("dark=%v plate rect = %+v, want content plus padding %+v", dark, plateRect, want)
		}
		img := tt.Image()
		paper := theme.Paper(dark)
		scrim := colorAt(img, 20, tableWindowH-20)
		// Every pixel of the sheet is opaque and none is the scrim: the
		// transparent page behind the overlay cannot show through. The
		// corners inside the radius belong to the rounded sheet, so the
		// sample starts past the radius.
		inset := int(plate.Radius) + 1
		for y := int(plateRect.Y) + inset; y < int(plateRect.Y+plateRect.H)-inset; y++ {
			for x := int(plateRect.X) + inset; x < int(plateRect.X+plateRect.W)-inset; x++ {
				c := colorAt(img, x, y)
				if c.A != 255 {
					t.Fatalf("dark=%v plate pixel (%d,%d) = %+v, not opaque", dark, x, y, c)
				}
				if closeColor(c, scrim) {
					t.Fatalf("dark=%v scrim shows through the plate at (%d,%d): %+v", dark, x, y, c)
				}
			}
		}
		// The padding is the theme's paper exactly, and the table's own
		// content is drawn on top of it.
		padding := colorAt(img, int(plateRect.X)+3, int(plateRect.Y+plateRect.H/2))
		if !closeColor(padding, paper) {
			t.Fatalf("dark=%v plate padding = %+v, want paper %+v", dark, padding, paper)
		}
		rule := uiColor(theme.MarkdownColors(dark).TableRule)
		ink, rulePixels := 0, 0
		for y := int(frame.Rect.Y); y < int(frame.Rect.Y+frame.Rect.H); y++ {
			for x := int(frame.Rect.X); x < int(frame.Rect.X+frame.Rect.W); x++ {
				c := colorAt(img, x, y)
				if closeColor(c, rule) {
					rulePixels++
				} else if !closeColor(c, paper) {
					ink++
				}
			}
		}
		if rulePixels == 0 {
			t.Fatalf("dark=%v no grid rule inside the plate", dark)
		}
		if ink == 0 {
			t.Fatalf("dark=%v no content differs from the plate paper", dark)
		}
	}
}

func TestSelectionCopyMatchesTheSnapshotGrid(t *testing.T) {
	snapshot := TableSnapshot{
		Cells: [][]string{
			{"A", "B", "C"},
			{"D"},
			{"G", "H", "I"},
		},
		HeaderRows: 1,
	}
	for _, zoom := range []float32{1, 2} {
		_, content, _ := renderTable(t, snapshot)
		content.view.Zoom = zoom
		// renderTable already painted once; repaint against the new zoom.
		tt := ui.NewTester(func() { content.Render() }, tableWindowW, tableWindowH)
		tt.SetDark(false)
		tt.Frame()
		layer := content.Selectable()
		startX, startY := runPoint(content, layer.Runs[0], 0)
		last := layer.Runs[len(layer.Runs)-1]
		endX, endY := runPoint(content, last, 1.2)
		tt.Press(startX, startY)
		tt.Move(endX, endY)
		tt.Release(endX, endY)
		tt.Frame()
		const want = "A\tB\tC\nD\t\t\nG\tH\tI"
		if got := layer.SelectedText(content.selection); got != want {
			t.Fatalf("zoom %v selected %q, want the %d×%d grid %q", zoom, got, snapshot.Rows(), snapshot.Columns(), want)
		}
		if got := strings.Count(layer.SelectedText(content.selection), "\n") + 1; got != snapshot.Rows() {
			t.Fatalf("zoom %v copy has %d rows, want %d", zoom, got, snapshot.Rows())
		}
	}
}

func TestPreviewAtTwiceDeviceScaleKeepsGeometryAndSelection(t *testing.T) {
	content := NewContent(gridSnapshot(), testFont(), nil)
	controls := &fakeControls{}
	content.Bind(controls)
	tt := ui.NewTester(func() { content.Render() }, tableWindowW, tableWindowH)
	tt.SetDark(false)
	tt.SetScale(2)
	tt.Frame()
	frame := tableFrame(content)
	if frame.Scale <= 0 {
		t.Fatalf("frame scale = %v", frame.Scale)
	}
	layer := content.Selectable()
	startX, startY := runPoint(content, layer.Runs[0], 0)
	endX, endY := runPoint(content, layer.Runs[3], 1.2)
	tt.Press(startX, startY)
	tt.Move(endX, endY)
	tt.Release(endX, endY)
	tt.Frame()
	if got, want := layer.SelectedText(content.selection), "A\tB\nC\tD"; got != want {
		t.Fatalf("2x device scale selected %q, want %q", got, want)
	}
	// Device scale changes pixels, not content-local geometry.
	if w, h := content.Size(); !nearly(w, newTableLayout(gridSnapshot(), testFont()).width) || !nearly(h, newTableLayout(gridSnapshot(), testFont()).height) {
		t.Fatalf("content size moved with device scale: (%v,%v)", w, h)
	}
}

// TestCellInkNeverBleedsIntoItsNeighbour is the pixel-level companion to the
// run invariant. It is guarded: this headless environment can lack a text
// shaper (no glyphs at all), so the test only asserts the leak when the first
// cell actually paints ink.
func TestCellInkNeverBleedsIntoItsNeighbour(t *testing.T) {
	snapshot := TableSnapshot{Cells: [][]string{{"MMMMMMMM", ""}}, HeaderRows: 0}
	tt, content, _ := renderTable(t, snapshot)
	tt.Frame()
	lay := content.layout
	img := tt.Image()
	paper := theme.Paper(false)
	frame := tableFrame(content)
	windowCell := func(c tableCell) ui.Rect {
		return ui.Rect{
			X: frame.Rect.X + (c.textRect.X+3)*frame.Scale,
			Y: frame.Rect.Y + (c.textRect.Y+3)*frame.Scale,
			W: max((c.textRect.W-6)*frame.Scale, 1),
			H: max((c.textRect.H-6)*frame.Scale, 1),
		}
	}
	countInk := func(box ui.Rect) int {
		n := 0
		for y := int(box.Y); y < int(box.Y+box.H); y++ {
			for x := int(box.X); x < int(box.X+box.W); x++ {
				if !closeColor(colorAt(img, x, y), paper) {
					n++
				}
			}
		}
		return n
	}
	first, second := windowCell(lay.cells[0]), windowCell(lay.cells[1])
	if first.W < 4 || second.W < 4 {
		t.Skip("cells too small to sample at this device scale")
	}
	if countInk(first) == 0 {
		t.Skip("text shaping is unavailable here, so there is no glyph ink to trace")
	}
	if n := countInk(second); n != 0 {
		t.Fatalf("%d ink pixels from the first cell appear in the empty neighbour", n)
	}
}
