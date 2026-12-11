package tablepreview

import (
	"math"
	"strings"
	"testing"

	tablemodel "github.com/wheregrassdreams/muse-editor/markdown/table"

	"github.com/wheregrassdreams/tarn/internal/ui/preview/viewer"
)

func testFont() Font { return Font{Size: 15, LineHeight: 1.5} }

func nearly(a, b float32) bool { return math.Abs(float64(a-b)) <= 0.01 }

func testSnapshot() TableSnapshot {
	return TableSnapshot{
		Cells: [][]string{
			{"Name", "Value", "Notes"},
			{"alpha", "1", "first"},
			{"bravo", "22", "second"},
		},
		Alignments: []tablemodel.Alignment{tablemodel.AlignmentLeft, tablemodel.AlignmentCenter, tablemodel.AlignmentRight},
		HeaderRows: 1,
	}
}

func TestLayoutIsIntrinsicAndPadsCellsLikeTheEditor(t *testing.T) {
	lay := newTableLayout(testSnapshot(), testFont())
	if len(lay.columns) != 3 || len(lay.rows) != 3 {
		t.Fatalf("layout shape = %d columns, %d rows", len(lay.columns), len(lay.rows))
	}
	if lay.width >= MaxContentWidth {
		t.Fatalf("a small table measured %v wide, want its natural width under %v", lay.width, MaxContentWidth)
	}
	if !nearly(lay.padX, 15*cellPadXEm) || !nearly(lay.padY, 15*cellPadYEm) {
		t.Fatalf("cell padding = (%v,%v)", lay.padX, lay.padY)
	}
	for c, w := range lay.columns {
		if w < 15*minColumnEm {
			t.Fatalf("column %d = %v, under the editor's six-em floor", c, w)
		}
	}
	for r, h := range lay.rows {
		if h < 15*1.5+2*lay.padY-0.01 {
			t.Fatalf("row %d = %v, under one line plus padding", r, h)
		}
	}
	if lay.height < 3*15*1.5 {
		t.Fatalf("layout height %v is shorter than three body lines", lay.height)
	}
	// The header row keeps the editor's header weight; body cells do not.
	if !lay.cells[0].header || lay.cells[0].weight != headerWeight {
		t.Fatalf("header cell = %+v", lay.cells[0])
	}
	if lay.cells[3].header || lay.cells[3].weight != 0 {
		t.Fatalf("body cell = %+v", lay.cells[3])
	}
}

func TestLayoutWrapsAColumnPastMaxContentWidth(t *testing.T) {
	long := strings.Repeat("A long cell that must wrap. ", 40)
	lay := newTableLayout(TableSnapshot{
		Cells:      [][]string{{"Header"}, {long}},
		Alignments: []tablemodel.Alignment{tablemodel.AlignmentLeft},
		HeaderRows: 1,
	}, testFont())
	if !nearly(lay.width, MaxContentWidth) {
		t.Fatalf("wrapped table width = %v, want the %v ceiling", lay.width, MaxContentWidth)
	}
	if len(lay.cells) < 2 || len(lay.cells[1].lines) < 2 {
		t.Fatalf("long cell lines = %d, want wrapping", len(lay.cells[len(lay.cells)-1].lines))
	}
	if lay.rows[1] <= 15*1.5+2*lay.padY+1 {
		t.Fatalf("wrapped row height = %v, want more than one line", lay.rows[1])
	}
}

func TestLayoutAlignsCellsInsideTheirColumns(t *testing.T) {
	lay := newTableLayout(TableSnapshot{
		Cells:      [][]string{{"L", "C", "R"}},
		Alignments: []tablemodel.Alignment{tablemodel.AlignmentLeft, tablemodel.AlignmentCenter, tablemodel.AlignmentRight},
	}, testFont())
	col := func(c int) tableCell { return lay.cells[c] }
	inner := func(c int) (float32, float32) {
		return lay.colX[c] + lay.padX, lay.columns[c] - 2*lay.padX
	}
	for c, want := range []string{"left", "center", "right"} {
		cell := col(c)
		line := cell.lines[0]
		start, width := inner(c)
		var got string
		switch {
		case nearly(line.rect.X, start):
			got = "left"
		case nearly(line.rect.X, start+width-line.rect.W):
			got = "right"
		case nearly(line.rect.X, start+(width-line.rect.W)/2):
			got = "center"
		}
		if got != want {
			t.Fatalf("column %d alignment = %s (x=%v inner=%v..%v w=%v), want %s", c, got, line.rect.X, start, start+width, line.rect.W, want)
		}
	}
}

func TestLayoutRunsFollowRowThenColumnAndCopyAsATable(t *testing.T) {
	snapshot := testSnapshot()
	lay := newTableLayout(snapshot, testFont())
	runs := lay.layer.Runs
	if len(runs) != 9 {
		t.Fatalf("runs = %d, want one per cell", len(runs))
	}
	for i, run := range runs {
		row, col := i/3+1, i%3+1
		if run.Row != row || run.Cell != col {
			t.Fatalf("run %d = row %d cell %d, want %d/%d", i, run.Row, run.Cell, row, col)
		}
	}
	for _, cell := range lay.cells {
		for i := 1; i < len(cell.lines); i++ {
			prev, next := cell.lines[i-1].rect, cell.lines[i].rect
			if next.Y < prev.Y+prev.H-0.01 {
				t.Fatalf("cell %d/%d lines overlap: %+v then %+v", cell.row, cell.col, prev, next)
			}
		}
	}
	last := len(runs) - 1
	sel := viewer.Selection{Active: true, Anchor: viewer.Caret{Run: 0}, Focus: viewer.Caret{Run: last, Offset: runeLen(runs[last].Text)}}
	const want = "Name\tValue\tNotes\nalpha\t1\tfirst\nbravo\t22\tsecond"
	if got := lay.layer.SelectedText(sel); got != want {
		t.Fatalf("selected table = %q, want %q", got, want)
	}
}

func TestLayoutHandlesRaggedEmptyAndWideCells(t *testing.T) {
	lay := newTableLayout(TableSnapshot{
		Cells: [][]string{
			{"H1", "H2", "H3"},
			{"only one"},
			{"", "中间", "日本語のセル"},
		},
		HeaderRows: 1,
	}, testFont())
	if len(lay.cells) != 9 {
		t.Fatalf("cells = %d, want every cell of a rectangular layout", len(lay.cells))
	}
	var empty, cjk []tableCell
	for _, cell := range lay.cells {
		if cell.row == 2 && cell.col == 0 {
			empty = append(empty, cell)
		}
		if cell.row == 2 && cell.col >= 1 {
			cjk = append(cjk, cell)
		}
	}
	if len(empty) != 1 || len(empty[0].lines) != 1 || empty[0].lines[0].text != "" {
		t.Fatalf("empty cell = %+v, want one empty run", empty)
	}
	for _, cell := range cjk {
		if cell.lines[0].text == "" || cell.lines[0].rect.W <= 0 {
			t.Fatalf("CJK cell %d/%d = %+v", cell.row, cell.col, cell.lines[0])
		}
	}
}

func runeLen(s string) int { return len([]rune(s)) }

func TestPlainTextStripsSupportedInlineMarkers(t *testing.T) {
	cases := []struct{ in, want string }{
		{`a \| b`, "a | b"},
		{"**bold** and *em*", "bold and em"},
		{"__strong__ _em_ ~~gone~~", "strong em gone"},
		{"`code` and [label](https://example.test)", "code and label"},
		{"![alt](img.png)", "alt"},
		{"snake_case_name stays", "snake_case_name stays"},
		{`\*literal\*`, "*literal*"},
		{"2 * 3 * 4", "2 * 3 * 4"},
		{"unclosed **marker", "unclosed **marker"},
	}
	for _, tc := range cases {
		if got := plainText(tc.in); got != tc.want {
			t.Errorf("plainText(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
